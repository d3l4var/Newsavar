#!/usr/bin/env bash
# icon: chart, flag, heart, palette, plane, gauge, bolt

cat <<TREEBLOCK
var TREE = [
    { slug: "${SLUG}", label: "${LABEL}", desc: "${DESC}", icon: "${ICON}", children: [
$(for child in "${CHILDREN[@]}"; do
  echo "      { slug: \"${child%%:*}\", label: \"${child#*:}\" },"
done)
    ]}
  ];
TREEBLOCK