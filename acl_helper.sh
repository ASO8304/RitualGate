#!/bin/bash
USER=$1
TARGET_DIR=$2
setfacl -m u:aso:rwx $TARGET_DIR
sleep 20 # 5 minutes
setfacl -x u:aso $TARGET_DIR
