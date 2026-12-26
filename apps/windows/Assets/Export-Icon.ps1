# Rebuild the checked-in Windows icon after editing Logo.xaml.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName PresentationFramework
$source = [IO.File]::ReadAllText((Join-Path $PSScriptRoot 'Logo.xaml'))
$logo = [Windows.Markup.XamlReader]::Parse($source)['MonitorLogo']
$sizes = 16, 20, 24, 32, 40, 48, 64, 96, 128, 256

# Render each size directly from the same vector as the desktop card.
$visual = [Windows.Media.DrawingVisual]::new()
$context = $visual.RenderOpen()
$context.DrawImage($logo, [Windows.Rect]::new(0, 0, 128, 128))
$context.Close()
$frames = foreach ($size in $sizes) {
    $dpi = 96 * $size / 128
    $bitmap = [Windows.Media.Imaging.RenderTargetBitmap]::new(
        $size, $size, $dpi, $dpi, [Windows.Media.PixelFormats]::Pbgra32)
    $bitmap.Render($visual)
    $encoder = [Windows.Media.Imaging.PngBitmapEncoder]::new()
    $encoder.Frames.Add([Windows.Media.Imaging.BitmapFrame]::Create($bitmap))
    $stream = [IO.MemoryStream]::new()
    $encoder.Save($stream)
    ,$stream.ToArray()
    $stream.Dispose()
}

# ICO header, one directory entry per PNG, then the images in directory order.
$output = [IO.MemoryStream]::new()
$writer = [IO.BinaryWriter]::new($output)
try {
    $writer.Write([uint16]0)
    $writer.Write([uint16]1)
    $writer.Write([uint16]$sizes.Count)
    $offset = 6 + 16 * $sizes.Count
    for ($i = 0; $i -lt $sizes.Count; $i++) {
        $dimension = [byte]($sizes[$i] % 256)
        $writer.Write([byte[]]@($dimension, $dimension, 0, 0))
        $writer.Write([uint16]1)
        $writer.Write([uint16]32)
        $writer.Write($frames[$i].Length)
        $writer.Write($offset)
        $offset += $frames[$i].Length
    }
    foreach ($frame in $frames) { $writer.Write([byte[]]$frame) }
    [IO.File]::WriteAllBytes((Join-Path $PSScriptRoot 'VpsMonitor.ico'), $output.ToArray())
} finally {
    $writer.Dispose()
}
