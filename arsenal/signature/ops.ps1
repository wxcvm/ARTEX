param(
  [ValidateSet('Export','Import','Sign','List')]
  [string]$Op = 'List',
  [string]$Thumbprint = '[THUMBPRINT]',
  [string]$Out = '[PATH]\cert.pfx',
  [string]$Password = '[PASSWORD]',
  [string]$File = '[PATH]\payload.exe'
)

$ErrorActionPreference = 'Stop'

switch ($Op) {
  'List' {
    Get-ChildItem Cert:\CurrentUser\My, Cert:\LocalMachine\My |
      Where-Object { $_.HasPrivateKey } |
      Select-Object Subject, Thumbprint, NotAfter | Format-Table -AutoSize
  }
  'Export' {
    $cert = Get-Item "Cert:\CurrentUser\My\$Thumbprint"
    $secure = ConvertTo-SecureString -String $Password -AsPlainText -Force
    Export-PfxCertificate -Cert $cert -FilePath $Out -Password $secure | Out-Null
    Write-Output "exported $Out"
  }
  'Import' {
    $secure = ConvertTo-SecureString -String $Password -AsPlainText -Force
    Import-PfxCertificate -FilePath $Out -CertStoreLocation Cert:\CurrentUser\My -Password $secure | Out-Null
    Write-Output "imported $Out"
  }
  'Sign' {
    $cert = Get-Item "Cert:\CurrentUser\My\$Thumbprint"
    $signtool = Get-Command signtool.exe -ErrorAction SilentlyContinue
    if (-not $signtool) { throw 'signtool.exe not found; install Windows SDK' }
    & $signtool.Source sign /sha1 $Thumbprint /fd SHA256 /tr http://timestamp.digicert.com /td SHA256 $File
  }
}
