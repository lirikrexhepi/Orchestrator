<#
.SYNOPSIS
    Validates Orchestrator release notes for end-user readability before tagging or publishing.
.EXAMPLE
    .\scripts\validate-release-notes.ps1 -Notes "- Faster startup on Windows`n- Cleaner update popup"
#>
param(
    [Parameter(Mandatory = $true)]
    [AllowEmptyString()]
    [string]$Notes
)

$ErrorActionPreference = "Stop"

$bullets = @(
    $Notes -split "`r?`n" |
        ForEach-Object { $_.Trim() } |
        Where-Object {
            $_ -ne "" -and
            $_ -notmatch '^(Release|Orchestrator)\s+v?\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$' -and
            $_ -notmatch '^v?\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$' -and
            $_ -notmatch '^chore\(release\):'
        } |
        ForEach-Object { ($_ -replace '^[-*\u2022]\s+', '').Trim() } |
        Where-Object { $_ -ne "" }
)

$violations = [System.Collections.Generic.List[string]]::new()

if ($bullets.Count -lt 1 -or $bullets.Count -gt 5) {
    $violations.Add("Expected 1 to 5 bullets, got $($bullets.Count).")
}

$totalChars = 0
$allowedCamelCase = @("macOS", "iPhone", "iPad", "iOS")
$pascalSymbolsPattern = '\b(SystemAppend|TurnInProgress|CleanBotVoice|GlassInput|BotStage|BotInspector|EffortPicker|NavRailUpdateButton|RequestAppUpdate|ActiveWorkStatus|QueueAppUpdate|InstallAppUpdate)\b'
$devTermsPattern = '(\b(ACP|RPC|SQLite|migration|worktree|prompt caching|compaction threshold|subagent|mutex|refactor|debounce|DOM|props|CSS|SHA-?256|Wails|Vite|TypeScript|goroutine|endpoint|payload|schema|commit|headless|stable-prefix|quick-reply|turn cap|tokens?\s*\d+|\d+k\s+compaction)\b|\bPR\s*#)'
$competitorsPattern = '\b(DuskBot|T3Code|Emdash|Cursor|Windsurf|Claude Code)\b'

for ($i = 0; $i -lt $bullets.Count; $i++) {
    $b = $bullets[$i]
    $n = $i + 1
    $totalChars += $b.Length

    if ($b.Length -gt 85) {
        $violations.Add("Bullet $n is $($b.Length) chars (max 85): `"$b`"")
    }

    $commaCount = ([regex]::Matches($b, ',')).Count
    if ($commaCount -gt 2) {
        $violations.Add("Bullet $n has $commaCount commas (max 2): `"$b`"")
    }

    if ($b.Contains(';')) {
        $violations.Add("Bullet $n contains a semicolon: `"$b`"")
    }

    if ($b.Contains('`')) {
        $violations.Add("Bullet $n contains backticks: `"$b`"")
    }

    if ($b -match '(?i)\.(go|ts|tsx|js|jsx|css|json|ps1|sql|md|exe|yml|yaml)\b') {
        $violations.Add("Bullet $n mentions a file extension (`"$($Matches[0])`"): `"$b`"")
    }

    if ($b -cmatch '\[[A-Z0-9_-]{3,}\]') {
        $violations.Add("Bullet $n contains a bracketed marker (`"$($Matches[0])`"): `"$b`"")
    }

    if ($b -match '---') {
        $violations.Add("Bullet $n contains a markdown divider (`"---`"): `"$b`"")
    }

    if ($b -match '\b[a-z]+_[a-z0-9_]+\b') {
        $violations.Add("Bullet $n contains a snake_case identifier (`"$($Matches[0])`"): `"$b`"")
    }

    foreach ($m in [regex]::Matches($b, '\b[a-z]+[A-Z][A-Za-z0-9]*\b')) {
        if ($allowedCamelCase -cnotcontains $m.Value) {
            $violations.Add("Bullet $n contains a camelCase identifier (`"$($m.Value)`"): `"$b`"")
        }
    }

    if ($b -cmatch $pascalSymbolsPattern) {
        $violations.Add("Bullet $n contains an internal symbol name (`"$($Matches[0])`"): `"$b`"")
    }

    if ($b -match $devTermsPattern) {
        $violations.Add("Bullet $n contains technical jargon (`"$($Matches[0])`"): `"$b`"")
    }

    if ($b -match $competitorsPattern) {
        $violations.Add("Bullet $n mentions a competitor or external tool (`"$($Matches[0])`"): `"$b`"")
    }
}

if ($totalChars -gt 380) {
    $violations.Add("Total release notes length is $totalChars chars (max 380).")
}

if ($violations.Count -gt 0) {
    $details = ($violations | ForEach-Object { "  - $_" }) -join "`n"
    $message = @"
Invalid release notes:
$details

Good examples:
  - Pick both Planner and Executor models for Orchestrator
  - Updates now wait automatically until running agents finish
  - Bots sound more natural and use less quota
"@
    throw $message
}

Write-Host "Release notes OK ($($bullets.Count) bullets, $totalChars chars)."
