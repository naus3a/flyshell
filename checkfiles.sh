#!/bin/sh
# Check a flyeye source tree against the file set and sizes it should have.
# Run it from the flyeye directory: sh checkfiles.sh
set -e
cat > /tmp/_want <<'EOF'
cam.go c3c2f766c9dad546827e516b9b09c672
config.go d63d3e580ff324cbac491b5c2f2907a1
draw.go 1328a2418ef6127d5f5009899135c096
egg_test.go eccd2fd640f683896c7d7a8cec03bd3b
feed.go 9b01224c4f107141fe1896444f657fc4
fly.go 72007b01e5ba556fed2f5b2f5385dd4d
fly_test.go a5b8baba710514fef782fdc2a48cc92a
font.go 1b9ec697172667036f5a86c7dd18222f
geom_test.go 8b7c7f9e1559ed3e046487b9ca383e7f
glow.go e41faf48eba85c46e46e5dcbb91558b9
glow_test.go 06abcb3a5cb82c023f144b40619266e1
layout.go 734de66c0a6f77b8607939198e42048d
logview.go c79666c4d05384182427086dabee16ba
logview_test.go d9892d1cc6fc77efdd7416fb26cc534a
main.go 4e9db339a32cacc58ea1cdaea81b1d0c
noise.go ba592628b3dcb9374d93ec62b5f25348
noise_test.go 357b731d428e01ac8c8fa103684ae74e
panel.go 5ffafe6920e1012db07a6fffcff4f852
panel_test.go 0602e396cae89087c8fbdf1f8dca2730
pilot_test.go a4bf61bc1ef8a25f424e46aa29b1e88b
signs.go 781d573ed3ac03ae58e3fe56a2bc7ee3
signs_test.go 49bfa5fdd5954092321dc84e2595ea3c
skyline.go 7dbd1aa7ec0cfedb42bae9d9c9eb9658
skyline_test.go 9a1b178f686fea0b414cef0b6c8a7152
thick.go a49f7cd928c8161b9a37201528fd9f20
thick_test.go f109e7462dad83040bfb92cb383e5138
tree.go fca5e73c24defdca5b6bf6a9c6a0de34
treeview.go 0d07ccf8bac54814d5aed23e1d700b97
treeview_test.go 40676eda837e0f275231dfa64377f686
ui.go 6d603e0e3042f782011526eab9692d07
ui_test.go d2241d140f782d5171f7ac7208194ed4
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