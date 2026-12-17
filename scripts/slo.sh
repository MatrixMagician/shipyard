#!/usr/bin/env bash
# SLO tooling for linkly. Needs only Docker (yq is used locally if present).
#   scripts/slo.sh generate   regenerate rules.generated.yaml from the Sloth spec
#   scripts/slo.sh check      fail on drift, then run promtool check and unit tests
set -euo pipefail

cd "$(dirname "$0")/.."
slo_dir=deploy/charts/linkly/slo

# Images are pinned by digest; the comment shows the release.
sloth=ghcr.io/slok/sloth@sha256:f0f0075b0d45c1cf684e92947508cc1d5bf573925f785f803a439b2306c8b9a5 # v0.16.0
prometheus=prom/prometheus@sha256:a6f2ddb4d32d78318cb4b13444db5bc15121785be19b74599ae1067a9a20761c # v3.17.0
yq_image=mikefarah/yq@sha256:fa87b3ad7c976c0bed64906caf15d7038da29b47d70259a613aa7694de6dc71b # v4.55.1

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
user=(--user "$(id -u):$(id -g)")

# $1 is the output file, inside $work.
sloth_generate() {
  docker run --rm "${user[@]}" -v "$PWD/$slo_dir:/slo:ro" -v "$work:/out" "$sloth" \
    generate -i /slo/linkly.sloth.yaml -o "/out/$1" >/dev/null 2>"$work/sloth.log" \
    || { cat "$work/sloth.log" >&2; echo "sloth generate failed" >&2; exit 1; }
}

# yq prints the .spec of a PrometheusRule on stdout.
spec_of() {
  if yq --version 2>/dev/null | grep -q mikefarah; then
    yq '.spec' "$1"
  else
    docker run --rm "${user[@]}" -v "$(dirname "$PWD/$1"):/in:ro" "$yq_image" '.spec' "/in/$(basename "$1")"
  fi
}

case "${1:-}" in
  generate)
    sloth_generate rules.generated.yaml
    cp "$work/rules.generated.yaml" "$slo_dir/rules.generated.yaml"
    ;;
  check)
    sloth_generate rules.generated.yaml
    if ! diff -u "$slo_dir/rules.generated.yaml" "$work/rules.generated.yaml"; then
      echo "rules.generated.yaml is stale or was edited by hand. Run: make slo" >&2
      exit 1
    fi
    spec_of "$slo_dir/rules.generated.yaml" > "$work/rules.yaml"
    cp "$slo_dir/tests.yaml" "$work/tests.yaml"
    promtool=(docker run --rm "${user[@]}" --entrypoint promtool -v "$work:/work:ro" -w /work "$prometheus")
    "${promtool[@]}" check rules rules.yaml
    "${promtool[@]}" test rules tests.yaml
    ;;
  *)
    echo "usage: $0 generate|check" >&2
    exit 2
    ;;
esac
