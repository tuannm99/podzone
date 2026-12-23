#!/bin/sh
# Renders every product and writes the template folders. Takes about an hour and a half on 4 cores.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
target=$(cd "$here/../../deployments/mockup-templates" && pwd)
work=${1:?usage: make.sh <folder for the work files>}
python=${PYTHON:-python3}
export STEP=0.012 MAP=4096 PYTHONPATH="$here"
export PYTHONDONTWRITEBYTECODE=1
mkdir -p "$work/w"
cd "$work"

clothes() { "$python" "$here/clothes.py" "$@"; }
for side in t-shirt:front t-shirt:back sweatshirt:front sweatshirt:back hoodie:front hoodie:back tote-bag:front; do
  product=${side%:*} side=${side#*:}
  clothes sim "$product" "$side" 0
  clothes map "$product" "$side" 0
  SAMPLES=24 clothes shoot "$product" "$side" 2000
  case $product in
    tote-bag) SAMPLES=16 clothes shoot "$product" "$side" 2000 hung ;;
    *)
      # With smaller steps the heavy fabrics do not close their seams in time.
      step=0.02
      [ "$product" = t-shirt ] && step=0.012
      STEP=$step clothes sim "$product" "$side" 0 worn
      SAMPLES=16 clothes shoot "$product" "$side" 2000 worn
      ;;
  esac
done
for side in left right; do
  SAMPLES=48 "$python" "$here/mug.py" "$side" 2000
  SAMPLES=24 "$python" "$here/mug.py" "$side" 2000 desk
done
SAMPLES=48 "$python" "$here/poster.py" 2000
SAMPLES=32 "$python" "$here/room.py" 2000
"$python" "$here/pack.py" out "$target"
