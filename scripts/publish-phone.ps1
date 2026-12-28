param([switch]$DryRun)

$ErrorActionPreference = "Stop"
$folder = "internal/remote/mobile"
$shared = @("tools/vite-file-icons.ts", "tools/file-icons.d.ts", ".github/workflows/ci.yml")

Set-Location (git rev-parse --show-toplevel)
git fetch -q origin main
if ($LASTEXITCODE -ne 0) { throw "Could not fetch main." }

$base = (git rev-parse FETCH_HEAD).Trim()
$source = (git rev-parse --short HEAD).Trim()
$index = Join-Path ([System.IO.Path]::GetTempPath()) ("phone-index-" + [guid]::NewGuid())

try {
    $env:GIT_INDEX_FILE = $index
    git read-tree $base
    git rm -r -f -q --cached --ignore-unmatch $folder
    git read-tree "--prefix=$folder/" "HEAD:$folder"
    if ($LASTEXITCODE -ne 0) { throw "Could not stage the phone app." }
    foreach ($file in $shared) {
        $blob = (git rev-parse "HEAD:$file").Trim()
        git update-index --add --cacheinfo "100644,$blob,$file"
    }
    $tree = (git write-tree).Trim()
    if ($LASTEXITCODE -ne 0 -or -not $tree) { throw "Could not write the phone tree." }
}
finally {
    Remove-Item Env:GIT_INDEX_FILE -ErrorAction SilentlyContinue
    Remove-Item $index -Force -ErrorAction SilentlyContinue
}

if ($tree -eq (git rev-parse "$base^{tree}").Trim()) {
    Write-Host "The hosted phone app is already up to date."
    return
}

$commit = (git commit-tree $tree -p $base -m "chore(phone): publish phone app from $source").Trim()
if ($DryRun) {
    Write-Host "[DryRun] Would push $commit to main:"
    git diff --stat $base $commit
    return
}

git push -q origin "${commit}:refs/heads/main"
if ($LASTEXITCODE -ne 0) { throw "Could not publish the phone app to main." }
Write-Host "Published the phone app from $source to main."
