#!/bin/sh
# Sourced by Bash, Zsh or a batch job. Leave job and image settings intact.
_setupmjr_prepare() (
    case "$1" in
        /*:*) printf '%s\n' 'setupmjr: SCRATCH cannot contain a cache path separator' >&2; return 1 ;;
        /*) ;;
        *) return 1 ;;
    esac
    [ -d "$1" ] && [ -w "$1" ] && [ -x "$1" ] || return 1

    umask 077
    shift
    for dest do
        if ! { [ -d "$dest" ] || mkdir -p "$dest"; } || ! [ -w "$dest" ] || ! [ -x "$dest" ]; then
            printf 'setupmjr: cannot prepare scratch at %s, keeping existing settings\n' "$dest" >&2
            return 1
        fi
    done
)

_setupmjr_scratch() {
    _setupmjr_prepare "$1" "$1/.local/share" "$1/.cache/singularity" "$1/.cache/apptainer" || return 0
    export XDG_DATA_HOME="${XDG_DATA_HOME-$1/.local/share}"
    export XDG_CACHE_HOME="${XDG_CACHE_HOME-$1/.cache}"
    export SINGULARITY_CACHEDIR="${SINGULARITY_CACHEDIR-$1/.cache/singularity}"
    export SINGULARITY_CACHE_DIR="${SINGULARITY_CACHE_DIR-$1/.cache/singularity}"
    export APPTAINER_CACHEDIR="${APPTAINER_CACHEDIR-$1/.cache/apptainer}"
    export APPTAINER_CACHE_DIR="${APPTAINER_CACHE_DIR-$1/.cache/apptainer}"
    export APPTAINER_TMPDIR="${APPTAINER_TMPDIR-$1/.cache/apptainer}"
}

_setupmjr_scratch "${SCRATCH:-${USER:+/scratch/$USER}}"
unset -f _setupmjr_scratch

setupmjr_native_r() (
    case "${1-}" in
        R|Rscript|*/R|*/Rscript) ;;
        *) printf '%s\n' 'usage: setupmjr_native_r R|Rscript [args...]' >&2; exit 2 ;;
    esac
    if [ -n "${APPTAINER_CONTAINER-}${SINGULARITY_CONTAINER-}" ]; then
        printf '%s\n' 'setupmjr: native R scratch is for the host only' >&2
        exit 1
    fi
    _setupmjr_root="${SCRATCH:-${USER:+/scratch/$USER}}"
    _setupmjr_library="$_setupmjr_root/renv/library"
    # Keep existing project libraries and their cache links.
    if [ -d "$_setupmjr_root/.local/lib/R/library" ]; then
        _setupmjr_library="$_setupmjr_root/.local/lib/R/library"
    fi
    if ! _setupmjr_prepare "$_setupmjr_root" "$_setupmjr_library" \
        "$_setupmjr_root/renv/state" "$_setupmjr_root/renv/sandbox" "$_setupmjr_root/renv/cache"; then
        printf '%s\n' 'setupmjr: native R needs writable scratch' >&2
        exit 1
    fi
    # Only defaults assigned here have an origin for child launchers.
    if [ -z "${RENV_PATHS_LIBRARY_ROOT+x}" ]; then
        RENV_PATHS_LIBRARY_ROOT="$_setupmjr_library"
        export R_PACKAGES_AUTO_RENV_PATHS_LIBRARY_ROOT="$RENV_PATHS_LIBRARY_ROOT"
    fi
    if [ -z "${RENV_PATHS_ROOT+x}" ]; then
        RENV_PATHS_ROOT="$_setupmjr_root/renv/state"
        export R_PACKAGES_AUTO_RENV_PATHS_ROOT="$RENV_PATHS_ROOT"
    fi
    if [ -z "${RENV_PATHS_SANDBOX+x}" ]; then
        RENV_PATHS_SANDBOX="$_setupmjr_root/renv/sandbox"
        export R_PACKAGES_AUTO_RENV_PATHS_SANDBOX="$RENV_PATHS_SANDBOX"
    fi
    if [ -z "${RENV_PATHS_CACHE+x}" ]; then
        RENV_PATHS_CACHE="$_setupmjr_root/renv/cache"
        export R_PACKAGES_AUTO_RENV_PATHS_CACHE="$RENV_PATHS_CACHE"
    fi
    export RENV_PATHS_LIBRARY_ROOT RENV_PATHS_ROOT RENV_PATHS_SANDBOX RENV_PATHS_CACHE
    "$@"
)
