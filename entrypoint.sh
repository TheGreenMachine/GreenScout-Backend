#!/bin/bash

set -x

MODE="${1:-test}" #! was prod

exec ./gs-backend "${MODE}"