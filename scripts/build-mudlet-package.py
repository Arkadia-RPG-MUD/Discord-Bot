#!/usr/bin/env python3
"""Create the installable Mudlet package from the checked-in Lua source files."""
from pathlib import Path
from xml.etree import ElementTree as ET
from zipfile import ZipFile, ZIP_DEFLATED
import sys
root = Path(__file__).resolve().parent.parent
files = ['arkadia_bot.lua','arkadia_radar.lua','arkadia_mob.lua','arkadia_config.lua']
# One script, sequential initialization; do/end isolates locals of each module.
code = '\n'.join('do\n'+(root/'mudlet'/f).read_text()+'\nend\n' for f in files)
package = ET.Element('MudletPackage', version='1.001')
sp = ET.SubElement(package,'ScriptPackage')
script = ET.SubElement(sp,'Script',isActive='yes',isFolder='no')
ET.SubElement(script,'name').text = 'ArkadiaBot'
ET.SubElement(script,'packageName').text = 'ArkadiaBot'
ET.SubElement(script,'script').text = code
ET.SubElement(script,'eventHandlerList')
version = '0.8.1'
manifest = f'mpackage = "ArkadiaBot"\nversion = "{version}"\ntitle = "Arkadia Bot"\ndescription = "Arkadia Bot shared Mudlet client"\n'
out = Path(sys.argv[1]) if len(sys.argv)>1 else root/'mudlet'/'ArkadiaBot.mpackage'
with ZipFile(out,'w',ZIP_DEFLATED) as z:
    z.writestr('ArkadiaBot.xml', ET.tostring(package, encoding='utf-8', xml_declaration=True))
    z.writestr('config.lua',manifest)
print(out)
