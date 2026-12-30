#!/usr/bin/env bash
# Keep the previous deployment entry point on the current schema and runner.
exec bash "$(dirname "$0")/deploy-workspace-vps.sh"
