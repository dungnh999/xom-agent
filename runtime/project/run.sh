#!/bin/sh
set -eu
# The socket accepts only stdin for a fixed image. Never interpolate project data.
exec docker run --init --rm -i --name xom-project-active --pull never \
  --user 1000:1000 --network none --read-only --cap-drop ALL \
  --security-opt no-new-privileges --pids-limit 192 --cpus 1 --memory 1280m \
  --memory-swap 1280m --shm-size 128m --log-driver none \
  --tmpfs /tmp:rw,exec,nosuid,nodev,size=512m,mode=1777 \
  --entrypoint /usr/bin/timeout xom-project:local -k 3s 300s node /opt/runner/main.mjs
