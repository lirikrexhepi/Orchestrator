$ErrorActionPreference = "Stop"

$validator = Join-Path $PSScriptRoot "validate-release-notes.ps1"
$passed = 0
$failed = 0

function Assert-Validator {
    param(
        [Parameter(Mandatory = $true)][string]$Name,
        [Parameter(Mandatory = $true)][AllowEmptyString()][string]$Notes,
        [Parameter(Mandatory = $true)][bool]$ExpectPass
    )

    $didPass = $false
    $errMsg = ""
    try {
        & $validator -Notes $Notes | Out-Null
        $didPass = $true
    } catch {
        $errMsg = $_.Exception.Message
    }

    if ($didPass -eq $ExpectPass) {
        $script:passed++
        $label = if ($ExpectPass) { "PASS" } else { "REJECT" }
        Write-Host "[OK] $label - $Name"
    } else {
        $script:failed++
        $expected = if ($ExpectPass) { "PASS" } else { "REJECT" }
        Write-Host "[FAIL] Expected $expected - $Name"
        if ($errMsg) {
            Write-Host "       Error: $errMsg"
        }
    }
}

# Expected failures
Assert-Validator -Name "bloated v1.2.37 notes" -ExpectPass $false -Notes (
    "- Port DuskBot voice & texting habits: explicit --- multi-bubble splits, result-first replies, no agent fluff or leaked [QUEUE_FOLLOWUP] markers`n" +
    "- Hyper-optimize bot usage: stable-prefix prompt caching order, medium-effort background default, 60k compaction threshold, 40-turn autonomous cap, and 3-turn fast quick replies"
)
Assert-Validator -Name "bloated v1.2.38 notes" -ExpectPass $false -Notes (
    "- Added Orchestrator Executor model selection alongside Planner in both the main picker and Bot settings, synced atomically to Antigravity config files`n" +
    "- Prevented silent model slippage on Antigravity ACP sessions by verifying model, effort, and mode confirmations and preserving OAuth tokens"
)
Assert-Validator -Name "backticks" -ExpectPass $false -Notes '- Fix `foo` bug'
Assert-Validator -Name "file extension" -ExpectPass $false -Notes "- Fixed app_update.go crash"
Assert-Validator -Name "snake_case" -ExpectPass $false -Notes "- Fixed bot_ask_user flow"
Assert-Validator -Name "camelCase" -ExpectPass $false -Notes "- Fixed appUpdate state"
Assert-Validator -Name "ACP jargon" -ExpectPass $false -Notes "- Fixed ACP bug"
Assert-Validator -Name "SQLite jargon" -ExpectPass $false -Notes "- Fixed SQLite lock"
Assert-Validator -Name "bracket marker" -ExpectPass $false -Notes "- Removed [QUEUE_FOLLOWUP] text"
Assert-Validator -Name "competitor name" -ExpectPass $false -Notes "- Copied DuskBot style"
Assert-Validator -Name "more than 5 bullets" -ExpectPass $false -Notes (
    "- Fix one`n- Fix two`n- Fix three`n- Fix four`n- Fix five`n- Fix six"
)
Assert-Validator -Name "single bullet over 85 chars" -ExpectPass $false -Notes (
    "- This single release note bullet is intentionally written to be much longer than eighty-five characters"
)
Assert-Validator -Name "more than 2 commas" -ExpectPass $false -Notes "- Added one, two, three, and four small tweaks"
Assert-Validator -Name "semicolon" -ExpectPass $false -Notes "- Faster bots; cleaner UI"
Assert-Validator -Name "empty notes" -ExpectPass $false -Notes ""

# Expected passes
Assert-Validator -Name "3 clean plain-English bullets" -ExpectPass $true -Notes (
    "- Updates now queue automatically while agents or bots are working`n" +
    "- Simpler, easier-to-read update notes in the update popup`n" +
    "- Cleaner monochrome update popover and progress indicators"
)
Assert-Validator -Name "GitHub allowed" -ExpectPass $true -Notes "- Better GitHub release checks"
Assert-Validator -Name "OpenCode allowed" -ExpectPass $true -Notes "- Faster OpenCode startup"
Assert-Validator -Name "single clean bullet" -ExpectPass $true -Notes "- Faster startup on Windows"

Write-Host ""
Write-Host "Summary: $passed passed, $failed failed."
if ($failed -gt 0) {
    exit 1
}
