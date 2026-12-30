#!/bin/bash
# Called in a fresh temporary directory by wine32.py.
set -euo pipefail
mkdir out
# Wine dlls/wow64cpu/cpu.c, Copyright 2021 Alexandre Julliard.
# Patch and affected code: LGPL-2.1-or-later. See LICENSES/Wine.txt.
patch -o cpu.c src/dlls/wow64cpu/cpu.c <<'PATCH'
--- a/dlls/wow64cpu/cpu.c
+++ b/dlls/wow64cpu/cpu.c
@@ -179,6 +179,15 @@
                    ".seh_pushreg %rdi\n\t"
                    ".seh_stackalloc 0x28\n\t"
                    ".seh_endprologue\n\t"
+                   "pushfq\n\t"
+                   "movw %cs,%dx\n\t"
+                   "testb $4,%dl\n\t"
+                   "jz 1f\n\t"
+                   "popfq\n\t"
+                   "jmp code_buffer+24\n\t"
+                   "1: popfq\n\t"
+                   ".globl resume_syscall_32to64\n\t"
+                   "resume_syscall_32to64:\n\t"
                    "xchgq %r14,%rsp\n\t"
                    "movl %edi,0x9c(%r13)\n\t"   /* context->Edi */
                    "movl %esi,0xa0(%r13)\n\t"   /* context->Esi */
@@ -204,14 +213,7 @@
                    "movl 0xa4(%r13),%ebx\n\t"   /* context->Ebx */
                    "movl 0xb4(%r13),%ebp\n\t"   /* context->Ebp */
                    "btrl $0,-4(%r13)\n\t"       /* cpu->Flags & WOW64_CPURESERVED_FLAG_RESET_STATE */
-                   "jc .Lsyscall_32to64_return\n\t"
-                   "movl 0xb8(%r13),%edx\n\t"   /* context->Eip */
-                   "movl %edx,(%rsp)\n\t"
-                   "movl 0xbc(%r13),%edx\n\t"   /* context->SegCs */
-                   "movl %edx,4(%rsp)\n\t"
-                   "movl 0xc4(%r13),%r14d\n\t"  /* context->Esp */
-                   "xchgq %r14,%rsp\n\t"
-                   "ljmp *(%r14)\n"
+
                    ".Lsyscall_32to64_return:\n\t"
                    "movq %rsp,%r14\n\t"
                    "movl 0xa8(%r13),%edx\n\t"   /* context->Edx */
@@ -247,6 +249,15 @@
                    ".seh_pushreg %rdi\n\t"
                    ".seh_stackalloc 0x28\n\t"
                    ".seh_endprologue\n\t"
+                   "pushfq\n\t"
+                   "movw %cs,%dx\n\t"
+                   "testb $4,%dl\n\t"
+                   "jz 1f\n\t"
+                   "popfq\n\t"
+                   "jmp code_buffer+36\n\t"
+                   "1: popfq\n\t"
+                   ".globl resume_unix_call_32to64\n\t"
+                   "resume_unix_call_32to64:\n\t"
                    "xchgq %r14,%rsp\n\t"
                    "movl %edi,0x9c(%r13)\n\t"   /* context->Edi */
                    "movl %esi,0xa0(%r13)\n\t"   /* context->Esi */
@@ -256,6 +267,9 @@
                    "movl %edx,0xb8(%r13)\n\t"   /* context->Eip */
                    "movl cs32_sel(%rip),%edx\n\t"
                    "movl %edx,0xbc(%r13)\n\t"   /* context->SegCs */
+                   "pushfq\n\t"
+                   "popq %rdx\n\t"
+                   "movl %edx,0xc0(%r13)\n\t"   /* context->EFlags */
                    "leaq 20(%r14),%rdx\n\t"
                    "movl %edx,0xc4(%r13)\n\t"   /* context->Esp */
                    "movq 4(%r14),%rcx\n\t"      /* handle */
@@ -264,14 +278,7 @@
                    "callq *__wine_unix_call_dispatcher(%rip)\n\t"
                    "movl %eax,0xb0(%r13)\n\t"   /* context->Eax */
                    "btrl $0,-4(%r13)\n\t"       /* cpu->Flags & WOW64_CPURESERVED_FLAG_RESET_STATE */
-                   "jc .Lsyscall_32to64_return\n\t"
-                   "movl 0xb8(%r13),%edx\n\t"   /* context->Eip */
-                   "movl %edx,(%rsp)\n\t"
-                   "movl 0xbc(%r13),%edx\n\t"   /* context->SegCs */
-                   "movl %edx,4(%rsp)\n\t"
-                   "movl 0xc4(%r13),%r14d\n\t"  /* context->Esp */
-                   "xchgq %r14,%rsp\n\t"
-                   "ljmp *(%r14)" )
+                   "jmp .Lsyscall_32to64_return" )


 /**********************************************************************
@@ -348,6 +355,14 @@
     thunk->unix_thunk.addr  = PtrToUlong( unix_call_32to64 );
     thunk->unix_thunk.cs    = cs64_sel;

+    /* One second attempt, then Wine's original entry. */
+    extern void resume_syscall_32to64(void), resume_unix_call_32to64(void);
+    struct thunk_opcodes *retry = (struct thunk_opcodes *)(code_buffer+24);
+    *retry = *thunk;
+    retry->syscall_thunk.op = PtrToUlong(&retry->syscall_thunk.addr);
+    retry->syscall_thunk.addr = PtrToUlong(resume_syscall_32to64);
+    retry->unix_thunk.op = PtrToUlong(&retry->unix_thunk.addr);
+    retry->unix_thunk.addr = PtrToUlong(resume_unix_call_32to64);
     NtProtectVirtualMemory( GetCurrentProcess(), (void **)&thunk, &size, PAGE_EXECUTE_READ, &old_prot );
     return STATUS_SUCCESS;
 }
PATCH
clang -target x86_64-w64-windows-gnu -c -O2 -Isrc/include -isystem src/include/msvcrt -D__WINESRC__ -D__WINE_PE_BUILD -D__WINE__ -D__WINE_USE_MSVCRT -D_NO_CRT_STDIO_INLINE cpu.c -o "out/cpu.o"
cat > "out/ntdll.def" <<'DEF'
LIBRARY ntdll.dll
EXPORTS
LdrDisableThreadCalloutsForDll
LdrGetDllHandle
NtProtectVirtualMemory
RtlCaptureContext
RtlFindExportedRoutineByName
RtlIsProcessorFeaturePresent
RtlWow64GetThreadContext
RtlWow64SetThreadContext
__wine_dbg_header
__wine_dbg_output
_vsnprintf
memcpy
DEF
printf '%s\n' 'LIBRARY wow64.dll' EXPORTS Wow64SystemServiceEx > "out/wow64.def"
{ echo 'LIBRARY wow64cpu.dll'; echo EXPORTS; awk -F'[(]' '/^@/{n=split($1,f," ");print f[n]}' src/dlls/wow64cpu/wow64cpu.spec; } > "out/wow64cpu.def"
dir="$PWD/llvm/bin"
cd out
for i in ntdll wow64; do "$dir/llvm-dlltool" -m i386:x86-64 -d "$i.def" -l "$i.lib"; done
"$dir/lld-link" -dll -nodefaultlib -entry:DllMain -out:wow64cpu.dll -def:wow64cpu.def -base:0x7a400000 /timestamp:0 cpu.o ntdll.lib wow64.lib
"$dir/llvm-readobj" --coff-exports wow64cpu.dll |grep 'Name:'
