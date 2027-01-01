#!/bin/sh
# Check a flyeye source tree against the file set and sizes it should have.
# Run it from the flyeye directory: sh checkfiles.sh
set -e
cat > /tmp/_want <<'EOF'
cam.go 855d3d041c08743f85853b35f50d5f57
config.go 7f8cbe04f9a062366b7533a9a049faa9
draw.go bc4d478cfd8c04b02ec09a8b8769809d
egg_test.go 29840e82f1e089ece66680642a5bd62e
feed.go 35d3ee1d6297bb475415a34bb5e4c820
font.go 1b9ec697172667036f5a86c7dd18222f
geom_test.go 8b7c7f9e1559ed3e046487b9ca383e7f
glow.go a293cf08b7ab6840907c22247526aa5a
layout.go c9eb8e4a452e2ab15dd0cf61d1a5da23
logview.go c79666c4d05384182427086dabee16ba
logview_test.go d9892d1cc6fc77efdd7416fb26cc534a
main.go 0ed4ac651d961bebb7754e7a2e5fb465
panel.go 07e372321940fb43fd66bf4031581efe
panel_test.go 44af4bf5875dfe646a5c4e2692f056c6
pilot_test.go 56b10da6460d3f3883dec63f6521c7ce
signs.go aabb46b7528c46dc7ce557a8651f6c72
signs_test.go e918e23c9208c6334c7dd0a9b72170e5
thick.go a49f7cd928c8161b9a37201528fd9f20
thick_test.go f109e7462dad83040bfb92cb383e5138
tree.go fca5e73c24defdca5b6bf6a9c6a0de34
treeview.go 0d07ccf8bac54814d5aed23e1d700b97
treeview_test.go 40676eda837e0f275231dfa64377f686
ui.go 0c9d55b16790edd6cee26afb272c8a6e
ui_test.go b5b181706ec09b0a23e7018627268289
EOF
missing=0
while read -r name sum; do
  if [ ! -f "$name" ]; then
    echo "MISSING  $name"
    missing=1
  elif [ "$(md5sum "$name" | cut -d' ' -f1)" != "$sum" ]; then
    echo "DIFFERS  $name"
    missing=1
  fi
done < /tmp/_want
for f in *.go; do
  grep -q "^$f " /tmp/_want || echo "EXTRA    $f"
done
[ "$missing" = 0 ] && echo "all files match"
rm -f /tmp/_want