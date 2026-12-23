#!/bin/sh
# Renders every product and writes the template folders. Takes about three hours on 4 cores.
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
for side in t-shirt:front t-shirt:back sweatshirt:front sweatshirt:back hoodie:front hoodie:back tote-bag:front tote-bag:back; do
  product=${side%:*} side=${side#*:}
  clothes sim "$product" "$side" 0
  clothes map "$product" "$side" 0
  SAMPLES=24 clothes shoot "$product" "$side" 2000
  case $product in
    tote-bag) [ "$side" = back ] || SAMPLES=16 clothes shoot "$product" "$side" 2000 hanging ;;
    *)
      # With smaller steps the heavy fabrics do not close their seams in time.
      step=0.02
      [ "$product" = t-shirt ] && step=0.012
      STEP=$step clothes sim "$product" "$side" 0 worn
      SAMPLES=16 clothes shoot "$product" "$side" 2000 worn
      ;;
  esac
done
export SAMPLES=16
view() { "$python" "$here/views.py" "$@" 2000; }
for product in t-shirt sweatshirt hoodie; do
  for view in left-sleeve right-sleeve left right fabric; do view "$product" "$view"; done
done
view t-shirt collar
for view in collar cuff; do view sweatshirt "$view"; done
for view in hood pocket cuff; do view hoodie "$view"; done
for view in handle fabric; do view tote-bag "$view"; done
for view in front above; do SAMPLES=48 "$python" "$here/mug.py" "$view" 2000; done
for side in left right; do
  SAMPLES=48 "$python" "$here/mug.py" "$side" 2000
  SAMPLES=24 "$python" "$here/mug.py" "$side-desk" 2000
done
for view in front corner side; do SAMPLES=48 "$python" "$here/poster.py" "$view" 2000; done
SAMPLES=32 "$python" "$here/room.py" 2000
"$python" "$here/pack.py" out "$target"
