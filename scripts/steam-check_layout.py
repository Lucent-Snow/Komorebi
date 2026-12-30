from pathlib import Path
import re,subprocess
h=Path('lsteam/unixlib.h').read_text() + '\n' + Path('lsteam/unixlib_generated.h').read_text()
cpp=Path('lsteam/unixlib_generated.cpp').read_text()
labels=re.findall(r'^    unix_(\w+),$',h,re.M)
for prefix in ('','wow64_'):
    table=cpp.split('__wine_unix_call_'+prefix+'funcs[] =\n{',1)[1].split('};',1)[0]
    entries=re.findall(r'^    (\w+),$',table,re.M)
    expect=[prefix+n for n in labels]
    print(prefix+'table entries:',len(entries),len(expect),'same order:',entries==expect)
    assert entries==expect
names=re.findall(r'^struct ((?!wow64_)\w+_params)\s*\{',h,re.M)
assert len(names)==len(set(names))
assert all('struct wow64_'+x in h for x in names)
def probe(kind,prefix):
    source_name='tmp/layout-'+kind
    output_name=source_name+'.ll'
    obj='c' if kind in ('x64','x86') else 'cpp'
    inp=Path(source_name+'.'+obj)
    header='steamclient_private.h' if obj=='c' else 'unix_private.h'
    inp.write_text('#include "'+header+'"\n__attribute__((used)) const unsigned int layout_probe[] = {\n'+',\n'.join('sizeof(struct '+prefix+x+')' for x in names)+'\n};\n')
    flags=['-Iinclude','-Iwine/include','-Ilsteam','-D__WINESRC__','-DSTEAM_API_EXPORTS','-Dprivate=public','-Dprotected=public','-S','-emit-llvm','-o',output_name,str(inp)]
    if obj=='c':
        target='x86_64-w64-windows-gnu' if kind=='x64' else 'i686-w64-windows-gnu'
        cmd=['clang','-target',target,'-std=gnu11','-isystem','wine/include/msvcrt','-D__WINE_PE_BUILD','-D__WINE__','-D__WINE_USE_MSVCRT','-D_UCRT']
    else:
        cmd=['clang++','-arch','x86_64','-std=c++17','-include','wchar.h','-DNOMINMAX','-DWINE_UNIX_LIB']
    subprocess.run(cmd+flags,check=True)
    data=[s for s in Path(output_name).read_text().splitlines() if 'layout_probe' in s and 'constant [' in s]
    assert len(data)==1
    sizes=list(map(int,re.findall(r'i32 (\d+)',data[0])))
    assert len(sizes)==len(names),(kind,len(sizes),len(names))
    return sizes
for pe,host,prefix in [('x64','unix',''),('x86','wow64','wow64_')]:
    a=probe(pe,''); b=probe(host,prefix)
    bad=[(k,v,w) for k,v,w in zip(names,a,b) if v!=w]
    print('layout',pe,len(a),'mismatch',len(bad),bad[:8])
    assert not bad
