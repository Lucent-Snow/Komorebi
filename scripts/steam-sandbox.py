from pathlib import Path
import json
here=Path.cwd().resolve()
sb='''(version 1)
(allow default)
(deny file-read* (subpath "/Users") (subpath "/Volumes") (subpath "/private/var/folders") (subpath "/private/tmp") (subpath "/private/var/tmp") (subpath "/var/root") (subpath "/private/var/root") (subpath "/System/Volumes/Data") (subpath "/Applications") (subpath "/opt") (subpath "/usr/local"))
(deny file-write* network* appleevent-send)
(deny mach-lookup (global-name "com.apple.audio.coreaudiod") (global-name "com.apple.windowserver.active"))
(allow file-write* (literal "/dev/null"))
'''
sb+='(allow file-read* file-write* (subpath '+json.dumps(str(here))+'))\n'
for folder in [*here.parents,Path('/var'),Path('/usr'),Path('/System'),Path('/Library'),Path('/Library/Developer'),Path('/etc'),Path('/private/var/db')]:
    sb+='(allow file-read-metadata (literal '+json.dumps(str(folder))+'))\n'
Path("build.sb").write_text(sb)
