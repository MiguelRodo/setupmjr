#!/bin/sh
# Sourced by Bash, Zsh or a batch job. Leave job and image settings intact.
_setupmjr_scratch() {
    case "$1" in
        /*:*) printf '%s\n' 'setupmjr: SCRATCH cannot contain a cache path separator' >&2; return 0 ;;
        /*) ;;
        *) return 0 ;;
    esac
    [ -d "$1" ] && [ -w "$1" ] && [ -x "$1" ] || return 0

    # Reuse existing project libraries so their cache links keep working.
    if [ -d "$1/.local/lib/R/library" ]; then
        set -- "$1" "$1/.local/lib/R/library"
    else
        set -- "$1" "$1/renv/library"
    fi

    # Never pass a cache list or a caller-supplied path to mkdir.
    if ! (
        umask 077
        for dest in "$1/.local/share" "$1/.cache/singularity" "$1/.cache/apptainer" \
            "$1/renv/state" "$2" "$1/renv/sandbox" "$1/renv/cache"; do
            { [ -d "$dest" ] || mkdir -p "$dest"; } && [ -w "$dest" ] && [ -x "$dest" ] || exit 1
        done
    ); then
        printf 'setupmjr: cannot prepare scratch under %s, keeping existing settings\n' "$1" >&2
        return 0
    fi

    export XDG_DATA_HOME="${XDG_DATA_HOME-$1/.local/share}"
    export XDG_CACHE_HOME="${XDG_CACHE_HOME-$1/.cache}"
    export SINGULARITY_CACHEDIR="${SINGULARITY_CACHEDIR-$1/.cache/singularity}"
    export SINGULARITY_CACHE_DIR="${SINGULARITY_CACHE_DIR-$1/.cache/singularity}"
    export APPTAINER_CACHEDIR="${APPTAINER_CACHEDIR-$1/.cache/apptainer}"
    export APPTAINER_CACHE_DIR="${APPTAINER_CACHE_DIR-$1/.cache/apptainer}"
    export APPTAINER_TMPDIR="${APPTAINER_TMPDIR-$1/.cache/apptainer}"

    export RENV_PATHS_ROOT="${RENV_PATHS_ROOT-$1/renv/state}"
    export RENV_PATHS_LIBRARY_ROOT="${RENV_PATHS_LIBRARY_ROOT-$2}"
    export RENV_PATHS_SANDBOX="${RENV_PATHS_SANDBOX-$1/renv/sandbox}"
    if [ -d /renv/cache ] && [ -r /renv/cache ] && [ -x /renv/cache ]; then
        export RENV_PATHS_CACHE="${RENV_PATHS_CACHE-$1/renv/cache:/renv/cache}"
    else
        export RENV_PATHS_CACHE="${RENV_PATHS_CACHE-$1/renv/cache}"
    fi
}

_setupmjr_scratch "${SCRATCH:-${USER:+/scratch/$USER}}"
unset -f _setupmjr_scratch
