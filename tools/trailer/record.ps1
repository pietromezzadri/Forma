# Records the trailer's segments (from shots.js) in hidden windows: each
# segment's frames become tools/trailer/out/seg/<name>.mp4 (near lossless),
# and the frames are deleted. Run from the repo root in PowerShell:
#   node tools/trailer/prep.js; node tools/trailer/shots.js
#   $env:FORMA_CAPTURE = 'tools/trailer/out/prep.json'; go run .   # the example models, once
#   tools/trailer/record.ps1 [segment names…]
param([string[]]$Only)
$root = Resolve-Path "$PSScriptRoot\..\.."
Set-Location $root
$exe = Join-Path $env:TEMP 'forma_trailer.exe'
go build -o $exe .
if ($LASTEXITCODE -ne 0) { throw 'build failed' }
$segs = Get-ChildItem tools\trailer\out\seg_*.json | ForEach-Object { $_.BaseName.Substring(4) }
if ($Only) { $segs = $segs | Where-Object { $Only -contains $_ } }
# the start-up time the boot clip shows: a release build (static, as
# tools/release/build.ps1 makes it) opened six times, the first to warm the
# disk cache, the median of the rest from its "ready in" log line
if ($segs -contains "boot") {
    $rel = Join-Path $env:TEMP "forma_boot.exe"
    $env:CGO_ENABLED = "1"
    go build -trimpath -ldflags "-s -w -extldflags=-static" -o $rel .
    if ($LASTEXITCODE -ne 0) { throw "release build failed" }
    $one = Join-Path $env:TEMP "forma_boot.json"
    $shot = Join-Path $env:TEMP "forma_boot"
    @{ width = 1920; height = 1080; out = $shot.Replace('\', '/'); shots = @(@{ name = 'first'; frames = 1; do = @('wait:6') }) } |
        ConvertTo-Json -Depth 4 | Set-Content -Encoding ascii $one
    $env:FORMA_CAPTURE = $one
    $ms = foreach ($i in 0..5) {
        $l = & $rel 2>&1 | Out-String
        if ($i -gt 0 -and $l -match 'ready in (\d+) ms') { [int]$Matches[1] }
    }
    Remove-Item Env:FORMA_CAPTURE
    $ms = @($ms | Sort-Object)
    $med = $ms[[int][math]::Floor($ms.Count / 2)]
    Set-Content -Encoding ascii tools\trailer\out\boot_ms.txt $med
    "boot       ready in $med ms (runs: $($ms -join ", "))"
}
foreach ($s in $segs) {
    $dir = "tools\trailer\out\seg\$s"
    $env:FORMA_CAPTURE = "tools\trailer\out\seg_$s.json"
    $log = & $exe 2>&1 | Out-String
    Remove-Item Env:FORMA_CAPTURE
    Set-Content -Encoding utf8 "tools\trailer\out\seg\$s.log" $log
    $n = (Get-ChildItem "$dir\frames" -Filter *.png -ErrorAction SilentlyContinue).Count
    if ($n -eq 0) { Write-Warning "$s recorded no frames (see out\seg\$s.log)"; continue }
    ffmpeg -loglevel error -y -framerate 30 -i "$dir\frames\f_%05d.png" -c:v libx264 -preset slow -crf 12 -pix_fmt yuv420p "tools\trailer\out\seg\$s.mp4"
    Remove-Item -Recurse "$dir\frames"
    $bad = ($log -split "`n" | Where-Object { $_ -match "can't find|capture: .*(unknown|error|fail)|panic" })
    "{0,-10} {1,5} frames ({2:n1} s){3}" -f $s, $n, ($n / 30), $(if ($bad) { "  ! " + ($bad -join ' | ') } else { '' })
}
