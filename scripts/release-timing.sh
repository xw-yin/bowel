#!/usr/bin/env bash
# Summarizes wall-clock timings for every job and step in a Release workflow
# run, writing Markdown to stdout and (when set) $GITHUB_STEP_SUMMARY.
#
# Usage:
#   scripts/release-timing.sh              # queries current GitHub Actions run
#   scripts/release-timing.sh jobs.json    # reads saved Jobs API JSON (tests)
set -euo pipefail

if [ "$#" -gt 0 ]; then
	JOBS_JSON="$(cat "$1")"
else
	JOBS_JSON="$(gh api --paginate --slurp "repos/${GITHUB_REPOSITORY}/actions/runs/${GITHUB_RUN_ID}/jobs")"
fi

report="$(printf '%s' "$JOBS_JSON" | jq -r '
  def parse_ts:
    if . == null or . == "" or startswith("0001-") then null
    else (sub("\\.[0-9]+Z$"; "Z") | fromdateiso8601)
    end;
  def dur($a; $b):
    ($a | parse_ts) as $sa | ($b | parse_ts) as $sb |
    if $sa == null or $sb == null then null
    elif ($sb - $sa) < 0 then 0
    else ($sb - $sa)
    end;

  (if type == "array" then (map(.jobs? // .) | add // []) else (.jobs // []) end)
  | map(select(.name != "timing"))
  | map(. + {
      start_s: (.started_at | parse_ts),
      end_s: (.completed_at | parse_ts),
      dur_s: dur(.started_at; .completed_at)
    })
  | . as $jobs
  | ($jobs | map(select(.conclusion != "skipped" and .start_s != null and .end_s != null))) as $ran
  | (if ($ran | length) > 0 then ($ran | map(.start_s) | min) else null end) as $min_s
  | (if ($ran | length) > 0 then ($ran | map(.end_s) | max) else null end) as $max_s
  | (if $min_s != null and $max_s != null then ($max_s - $min_s) else 0 end) as $wall_s
  | ($ran | map(select(.name | test("^(macos|linux|windows|android)")))) as $builds
  | (if ($builds | length) > 0 then ($builds | max_by(.dur_s)) else null end) as $crit_build
  | [
      "## Release pipeline timing",
      "",
      "- **End-to-end wall time** (excluding timing job): **\($wall_s)s**",
      (if $crit_build != null then
        "- **Build-stage critical path**: **\($crit_build.name)** (**\($crit_build.dur_s)s**)"
      else empty end),
      "",
      "### Jobs",
      "",
      "| Job | Conclusion | Offset | Duration |",
      "|---|---|---:|---:|",
      ($jobs | sort_by(.start_s // 9999999999, .name)[] |
        "| \(.name) | \(.conclusion // .status) | " +
        (if .start_s != null and $min_s != null and .conclusion != "skipped" then "+\(.start_s - $min_s)s" else "-" end) +
        " | " +
        (if .dur_s != null and .conclusion != "skipped" then "\(.dur_s)s" else "-" end) +
        " |"
      ),
      "",
      "### Steps (>= 1s)",
      "",
      ($ran | sort_by(.start_s, .name)[] |
        "#### \(.name) (\(.dur_s)s)",
        "",
        "| # | Step | Conclusion | Duration |",
        "|---:|---|---|---:|",
        ((.steps // [])[]
          | . + { sd: dur(.started_at; .completed_at) }
          | select(.sd != null and .sd >= 1)
          | "| \(.number) | \(.name | gsub("\\|"; "\\\\|")) | \(.conclusion // .status) | \(.sd)s |"
        ),
        ""
      )
    ] | join("\n")
')"

printf '%s\n' "$report"
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
	printf '%s\n' "$report" >>"$GITHUB_STEP_SUMMARY"
fi
