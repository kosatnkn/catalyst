#!/bin/bash
# NOTE: pipefail makes a failure anywhere in a pipeline (ex: curl in 'curl | tar') fail the script
set -eo pipefail

CATALYST_BASE="https://github.com/kosatnkn/catalyst"
CATALYST_REF="<ph_ref>"
CATALYST_MODULE="github.com/kosatnkn/catalyst/v3"

show_help() {
  echo -e "
Usage: $0 --module=<go_module_name> [--dir=<working_dir>]
Options:
  --module     (Required) Go module path (e.g., example.com/sampler)
  --dir        (Optional) Target directory (default: current directory)
  -y, --yes    Answer 'yes' to confirmation prompt
  -h, --help   Display this help message
Example:
  $0 --module example.com/dummyuser/sampler --dir ./projects"
}

# messages
msg_info() {
  echo -e "⦁ $1"
}

msg_err() {
  echo -e "⨉ $1"
}

msg_success() {
  echo -e "✔ $1"
}

msg_ongoing() {
  echo -e "⨠ $1"
}

msg_done() {
  echo -e "✔ Done"
}

msg_complete() {
  echo -e "✔✔ Complete!"
}

prompt_yes_no() {
  local msg="∆ Are you sure?"
  local decline="⦸ Declined, Stopped!"
  local proceed="⨠ Proceeding..."

  while true; do
    read -r -p "${msg} [Y/n]: " input

    case ${input} in
    [yY][eE][sS] | [yY])
      echo -e "${proceed}"
      return 0
      ;;
    [nN][oO] | [nN])
      echo -e "${decline}"
      exit 1
      ;;
    esac
  done
}

# remove the project dir created by this script, so that the script can be re-run
# NOTE: only called before anything else is done in the project dir (ex: a failed download)
remove_project_dir() {
  cd "${WORKING_DIR}" && rm -rf "${PROJECT_DIR}"
}

# safety gate: halt if not inside the project dir
# NOTE: guards every destructive step (rm, sed -i, file writes)
ensure_in_project_dir() {
  [[ "$(pwd)" == "${PROJECT_PATH}" ]] || { msg_err "Not in '${PROJECT_PATH}', exiting!"; exit 1; }
}

# parse args
CONFIRM=false
while [[ $# -gt 0 ]]; do
  case "$1" in
    --module)
      MODULE="$2"
      shift 2
      ;;
    --module=*)
      MODULE="${1#*=}"
      shift
      ;;
    --dir)
      WORKING_DIR="$2"
      shift 2
      ;;
    --dir=*)
      WORKING_DIR="${1#*=}"
      shift
      ;;
    -y|--yes)
      CONFIRM=true
      shift
      ;;
    -h|--help)
      show_help
      exit 0
      ;;
    *)
      msg_err "Unknown option '$1'"
      show_help
      exit 1
      ;;
  esac
done

# validate
if [[ -z "${MODULE}" ]]; then
  msg_err "'--module' is required"
  show_help
  exit 1
fi

# set defaults
if [[ -z "${WORKING_DIR}" ]]; then
  WORKING_DIR="$(pwd)"
fi

# normalize path (remove trailing slash)
WORKING_DIR="${WORKING_DIR%/}"

#infer project dir from go module
PROJECT_DIR=$(basename "$MODULE")
# If it ends with /vN (where N is a number), remove that suffix
if [[ "$PROJECT_DIR" =~ ^v[0-9]+$ ]]; then
  # If last part is version, get the previous segment
  PROJECT_DIR=$(basename "$(dirname "$MODULE")")
fi

# confirm
msg_info "Go module:          ${MODULE}"
msg_info "Working directory:  ${WORKING_DIR}"
msg_info "Project directory:  ${PROJECT_DIR}"
if [[ ${CONFIRM} = false ]]; then
  prompt_yes_no
fi

msg_ongoing "Switching to working directory '${WORKING_DIR}'..."
cd "${WORKING_DIR}"
# NOTE: made absolute, so that it still points to the same dir after changing in to the project dir
WORKING_DIR="$(pwd)"
msg_done

msg_ongoing "Creating project directory '${PROJECT_DIR}' in '${WORKING_DIR}'..."
if [[ -d "${PROJECT_DIR}" ]]; then
  msg_err "A directory with the name '${PROJECT_DIR}' already exists in '${WORKING_DIR}'"
  exit 1
fi
mkdir "${PROJECT_DIR}"
msg_done

# NOTE: it is very important that you change dir to project dir
# safety gates are implemented to halt operation if it detects that you are not in the correct dir
cd "${PROJECT_DIR}"
PROJECT_PATH="$(pwd)"

# get source
# NOTE: downloaded to a temp file first, so that a failed or partial download never reaches tar,
# and so that curl can retry safely (a retry while writing to a pipe can send duplicate data in to tar)
ARCHIVE="$(mktemp)"
trap 'rm -f "${ARCHIVE}"' EXIT

msg_ongoing "Downloading '${CATALYST_REF}' from '${CATALYST_BASE}'..."
ensure_in_project_dir
# NOTE: '--fail' makes curl exit with an error on an HTTP error (ex: 404 for an unknown ref)
# instead of saving the error page as the archive
if ! curl --fail --silent --show-error --location --retry 3 --output "${ARCHIVE}" "${CATALYST_BASE}/archive/${CATALYST_REF}.tar.gz"; then
  msg_err "Could not download '${CATALYST_REF}' from '${CATALYST_BASE}'"
  remove_project_dir
  exit 1
fi
msg_done

msg_ongoing "Extracting files to '$(pwd)'..."
ensure_in_project_dir
if ! tar --extract --gzip --strip-components=1 --file "${ARCHIVE}"; then
  msg_err "Could not extract the archive of '${CATALYST_REF}'"
  remove_project_dir
  exit 1
fi
msg_done

# remove dirs and files
msg_ongoing "Cleaning up..."
ensure_in_project_dir
REMOVE_LIST=(
  ".github"
  "docs/img/*.drawio.*"
  "LICENSE"
  "README.md"
  "NOTES.md"
  "new.sh"
)
for item in "${REMOVE_LIST[@]}"; do
  # NOTE: intentionally unquoted so that glob patterns (ex: '*.drawio.*') expand
  rm -rf ${item} 2>/dev/null || true
  msg_success "Removed, '${item}'"
done

# remove catalyst specific sections from files
msg_ongoing "Removing Catalyst specific sections from 'Makefile'..."
ensure_in_project_dir
sed -i '/^# >>> catalyst-only/,/^# <<< catalyst-only/d' Makefile && sed -i '${/^$/d}' Makefile

# replace following
# github.com/kosatnkn/catalyst/v3 with <new_module_name>
msg_ongoing "Updating go module and references..."
ensure_in_project_dir
# NOTE: null delimited so that file names with spaces are handled
find . -type f ! -path "*/.git/*" -print0 | while IFS= read -r -d '' file; do
  # only touch text files
  [[ "$(file --brief --mime-type "${file}")" == text/* ]] || continue

  before=$(md5sum "${file}")
  sed -i -e "s#${CATALYST_MODULE}#${MODULE}#g" "${file}"
  after=$(md5sum "${file}")
  if [[ "${before}" != "${after}" ]]; then
    msg_success "Updated, '${file}'"
  fi
done

# create necessary files
msg_ongoing "Creating 'README.md'..."
ensure_in_project_dir
# NOTE: a heredoc, so that the double quotes in the HTML are kept as they are
cat > README.md <<EOF
# ${PROJECT_DIR}

TODO: Add content

---
<img src="docs/img/catalyst_logo.svg" alt="catalyst" width="14"/>&nbsp;Based on [kosatnkn/catalyst](https://github.com/kosatnkn/catalyst) (${CATALYST_REF})
EOF
msg_done

msg_complete
