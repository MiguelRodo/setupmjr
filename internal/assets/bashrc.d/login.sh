#!/usr/bin/env bash

# setupmjr auth adds loaders here. Keep credentials out of startup files.
# Preserve the legacy HF_PAT alias without tracing its value.
case $- in *x*) set +x; _setupmjr_hf_trace=1 ;; *) _setupmjr_hf_trace=0 ;; esac
if [ -n "${HF_PAT:-}" ]; then
    export HF_PAT
    export HF_TOKEN="$HF_PAT"
fi
if [ "$_setupmjr_hf_trace" = 1 ]; then unset _setupmjr_hf_trace; set -x; else unset _setupmjr_hf_trace; fi
