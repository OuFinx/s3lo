# The README demo. Run it through scripts/demo.sh, which builds the images first.
# It uses a local folder as the store, so recording needs no cloud account.
Output demo.gif

Set Shell bash
Set FontSize 18
Set Width 1200
Set Height 300
Set Padding 24
Set Theme "Catppuccin Mocha"
Set TypingSpeed 40ms

Hide
Type "export PS1='$ '; clear" Enter
Sleep 500ms
Show

Type "# a folder works like a bucket: s3://, gs://, az:// or local://" Enter
Type "s3lo push myapp:1.0 local://./store/myapp:1.0" Enter
Wait+Screen@60s /Done\./
Sleep 1500ms

Type "clear" Enter
Type "# 1.1 changes one file inside a big layer: only its chunks are uploaded" Enter
Type "s3lo push myapp:1.1 local://./store/myapp:1.1" Enter
Wait+Screen@60s /Done\./
Sleep 3s

Type "clear" Enter
Type "# read one file without pulling the image" Enter
Type "s3lo cat local://./store/myapp:1.1 /app/config.ini" Enter
Sleep 2500ms

Type "clear" Enter
Type "# or serve the folder as a registry that docker and containerd can pull from" Enter
Type "s3lo serve local://./store/ --port 5055 &" Enter
Sleep 1500ms
Type "curl -s localhost:5055/v2/myapp/manifests/1.1 | head -c 220; echo ..." Enter
Sleep 4s
