package main

import (
	"bufio"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"os/exec"
	"regexp"
	"time"

	"gopkg.in/yaml.v2"
)

// ------------------ YAML structures ------------------

type Step struct {
	Type      string `yaml:"type"`       // "exec" or "file"
	Value     string `yaml:"value"`      // path of script or file
	Key       string `yaml:"key"`        // audit key label
	MaxDelay  int    `yaml:"max_delay"`  // in seconds
	MatchUser string `yaml:"match_user"` // optional
}

type UserSequence struct {
	Sequence []Step `yaml:"sequence"`
}

type UsersYAML struct {
	Users map[string]UserSequence `yaml:"users"`
}

// ------------------ Sequence state ------------------

type UserState struct {
	Index    int
	LastTime time.Time
}

// ------------------ Audit event ------------------

type AuditEvent struct {
	Type     string
	Value    string
	Key      string
	ExecPath string
	User     string
	Time     time.Time
}

// ------------------ Global variables ------------------

var (
	userSequences map[string]UserSequence
	userStates    map[string]*UserState
)

// ------------------ Load YAML ------------------

func loadSequences(filename string) error {
	data, err := ioutil.ReadFile(filename)
	if err != nil {
		return err
	}
	var users UsersYAML
	if err := yaml.Unmarshal(data, &users); err != nil {
		return err
	}
	userSequences = users.Users
	return nil
}

// ------------------ Matching ------------------

func matchEvent(step Step, event AuditEvent) bool {
	// Check audit key
	if step.Key != "" && step.Key != event.Key {
		return false
	}

	// Check value (exec path or file path)
	if step.Value != "" {
		if step.Type == "exec" && step.Value != event.ExecPath {
			return false
		}
		if step.Type == "file" && step.Value != event.Value {
			return false
		}
	}

	// Optional user check
	if step.MatchUser != "" && step.MatchUser != event.User {
		return false
	}

	return true
}

// ------------------ Process event ------------------

func processEvent(user string, event AuditEvent) {
	state, ok := userStates[user]
	if !ok {
		fmt.Printf("[Error] Unknown user '%s'\n", user)
		return
	}

	sequence, ok := userSequences[user]
	if !ok || len(sequence.Sequence) == 0 {
		fmt.Printf("[Error] No sequence for user '%s'\n", user)
		return
	}

	step := sequence.Sequence[state.Index]

	// Anti-replay / timeout
	if !state.LastTime.IsZero() && time.Since(state.LastTime) > time.Duration(step.MaxDelay)*time.Second {
		fmt.Printf("[Daemon] %s step timeout. Resetting.\n", user)
		state.Index = 0
	}

	if matchEvent(step, event) {
		state.Index++
		state.LastTime = time.Now()
		fmt.Printf("[STATE] %s advanced to %d/%d (step matched: %s)\n",
			user, state.Index, len(sequence.Sequence), step.Value)

		if state.Index == len(sequence.Sequence) {
			fmt.Printf("[STATE] %s sequence complete! triggering ACL.\n", user)
			triggerACL(user, "/tmp/test.sh") // hardcoded target for now
			state.Index = 0
		}
	} else {
		fmt.Printf("[STATE] %s step incorrect. Resetting.\n", user)
		state.Index = 0
	}
}

// ------------------ ACL trigger ------------------

func triggerACL(user string, target string) {
	cmd := exec.Command("sudo", "/home/aso/Documents/GitHub/RitualGate/acl_helper.sh", user, target)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	fmt.Printf("[Debug] Running: sudo %s %s %s\n",
		"/home/aso/Documents/GitHub/RitualGate/acl_helper.sh", user, target)

	if err := cmd.Run(); err != nil {
		fmt.Printf("[Error] ACL helper failed: %v\n", err)
	}
}

// ------------------ Audit log watcher ------------------

func watchAuditLog(events chan<- AuditEvent) {
	file, err := os.Open("/var/log/audit/audit.log")
	if err != nil {
		log.Fatalf("Failed to open audit log: %v", err)
	}
	defer file.Close()

	// Seek to end for live tail
	fi, _ := file.Stat()
	file.Seek(fi.Size(), 0)

	reader := bufio.NewReader(file)

	// Regex for key label
	keyRe := regexp.MustCompile(`key="([^"]+)"`)
	// Regex for PATH name
	pathRe := regexp.MustCompile(`name=([^\s]+)`)

	fmt.Println("[Audit Watcher] Tailing /var/log/audit/audit.log...")

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}

		event := AuditEvent{
			Time: time.Now(),
		}

		if keyRe.MatchString(line) {
			event.Key = keyRe.FindStringSubmatch(line)[1]
		}

		if pathRe.MatchString(line) {
			event.ExecPath = pathRe.FindStringSubmatch(line)[1]
		}

		// Identify type: exec/file
		if matched, _ := regexp.MatchString(`type=EXECVE`, line); matched {
			event.Type = "exec"
		} else if matched, _ := regexp.MatchString(`type=CREATE|type=OPEN`, line); matched {
			event.Type = "file"
		} else {
			continue
		}

		// user from auid
		userRe := regexp.MustCompile(`auid=(\d+)`)
		if userRe.MatchString(line) {
			event.User = userRe.FindStringSubmatch(line)[1]
		}

		event.Value = event.ExecPath // fallback
		events <- event
	}
}

// ------------------ Main ------------------

func main() {
	// Load sequences
	if err := loadSequences("users.yaml"); err != nil {
		fmt.Printf("Error loading sequences: %v\n", err)
		os.Exit(1)
	}

	// Initialize states
	userStates = make(map[string]*UserState)
	for user, seq := range userSequences {
		if len(seq.Sequence) > 0 {
			userStates[user] = &UserState{Index: 0}
		} else {
			fmt.Printf("[Warning] User '%s' has empty sequence\n", user)
		}
	}

	// Event channel
	events := make(chan AuditEvent, 100)

	go func() {
		for e := range events {
			for user := range userSequences {
				processEvent(user, e)
			}
		}
	}()

	// Watch audit log
	watchAuditLog(events)
}
