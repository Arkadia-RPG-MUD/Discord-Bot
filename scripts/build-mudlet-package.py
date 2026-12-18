#!/usr/bin/env python3
"""Create the installable Mudlet package from the checked-in Lua source files."""
from pathlib import Path
from xml.etree import ElementTree as ET
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED
import re
import sys
root = Path(__file__).resolve().parent.parent
files = ['arkadia_bot.lua','arkadia_radar.lua','arkadia_mob.lua','arkadia_registry.lua','arkadia_bp.lua','arkadia_lg.lua','arkadia_updater.lua','arkadia_calendar.lua','arkadia_config.lua']
# One script, sequential initialization; do/end isolates locals of each module.
code = '\n'.join('do\n'+(root/'mudlet'/f).read_text()+'\nend\n' for f in files)
package = ET.Element('MudletPackage', version='1.001')
sp = ET.SubElement(package,'ScriptPackage')
script = ET.SubElement(sp,'Script',isActive='yes',isFolder='no')
ET.SubElement(script,'name').text = 'ArkadiaBot'
ET.SubElement(script,'packageName').text = 'ArkadiaBot'
ET.SubElement(script,'script').text = code
ET.SubElement(script,'eventHandlerList')
versions = re.findall(r'^ArkadiaBot\.version\s*=\s*"([0-9]+\.[0-9]+\.[0-9]+)"\s*$', (root/'mudlet'/'arkadia_bot.lua').read_text(), re.M)
if len(versions) != 1 or not re.fullmatch(r'(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)', versions[0]):
    raise SystemExit('Expected exactly one ArkadiaBot.version = "X.Y.Z" in arkadia_bot.lua')
version = versions[0]
manifest = f'mpackage = "ArkadiaBot"\nversion = "{version}"\ntitle = "Arkadia Bot"\ndescription = "Arkadia Bot shared Mudlet client"\n'
out = Path(sys.argv[1]) if len(sys.argv)>1 else root/'mudlet'/'ArkadiaBot.mpackage'
with ZipFile(out,'w',ZIP_DEFLATED) as z:
    # Stable archive metadata: repeated builds of unchanged sources are identical.
    for name, content in [('ArkadiaBot.xml', ET.tostring(package, encoding='utf-8', xml_declaration=True)), ('config.lua', manifest)]:
        info = ZipInfo(name, date_time=(1980, 1, 1, 0, 0, 0))
        info.compress_type = ZIP_DEFLATED
        info.create_system = 3
        info.external_attr = 0o100644 << 16
        z.writestr(info, content)
print(out)
