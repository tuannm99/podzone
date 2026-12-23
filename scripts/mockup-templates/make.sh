#!/bin/sh
# Renders every product and writes the template folders. Takes about half an hour on 4 cores.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
target=$(cd "$here/../../deployments/mockup-templates" && pwd)
work=${1:?usage: make.sh <folder for the work files>}
python=${PYTHON:-python3}
export STEP=0.012 MAP=4096 PYTHONPATH="$here"
export PYTHONDONTWRITEBYTECODE=1
mkdir -p "$work/w"
cd "$work"

for side in t-shirt:front t-shirt:back sweatshirt:front sweatshirt:back hoodie:front hoodie:back tote-bag:front; do
  for job in sim map shoot; do
    SAMPLES=24 "$python" "$here/clothes.py" "$job" "${side%:*}" "${side#*:}" 2000
  done
done
SAMPLES=48 "$python" "$here/mug.py" left 2000
SAMPLES=48 "$python" "$here/mug.py" right 2000
SAMPLES=48 "$python" "$here/poster.py" 2000
"$python" "$here/pack.py" out "$target"
