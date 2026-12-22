#!/bin/bash
#
# Copyright (C) 2007 The Android Open Source Project
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Set up prog to be the path of this script, including following symlinks,
# and set up progdir to be the fully-qualified pathname of its directory.

prog="$0"
while [ -h "${prog}" ]; do
    fullprog=`/bin/ls -ld "${prog}"`
    fullprog=`expr "${fullprog}" : ".* -> \(.*\)$"`
    if expr "x${fullprog}" : 'x/' >/dev/null; then
        prog="${fullprog}"
    else
        progdir=`dirname "${prog}"`
        prog="${progdir}/${fullprog}"
    fi
done

oldwd=`pwd`
progdir=`dirname "${prog}"`
cd "${progdir}"
progdir=`pwd`
prog="${progdir}"/`basename "${prog}"`
cd "${oldwd}"

jarfile=`basename "${prog}"`.jar
jardir="${progdir}"

if [ ! -r "${jardir}/${jarfile}" ]; then
    jardir=`dirname "${progdir}"`/framework
fi

if [ ! -r "${jardir}/${jarfile}" ]; then
    echo `basename "${prog}"`": can't find ${jarfile}"
    exit 1
fi

declare -a javaOpts=()
while expr "x$1" : 'x-J' >/dev/null; do
    opt=`expr "$1" : '-J-\{0,1\}\(.*\)'`
    javaOpts+=("-${opt}")
    shift
done

if [ "${YVD_KSP_ACCEL:-0}" = "1" ] && [ "${jarfile}" = "kotlin-ksp-client.jar" ]; then
    yvd_ksp_bin="${YVD_KSP_BIN:-${YVD_KSP_ACCEL_BIN:-tools/yv-accel/target/release/yv-ksp-accel}}"
    if [ -x "${yvd_ksp_bin}" ]; then
        export YVD_REAL_KSP_CMD="java ${javaOpts[*]} -jar ${jardir}/${jarfile}"
        exec "${yvd_ksp_bin}" "$@"
    fi
fi

if [ "${YVD_D8_ACCEL:-0}" = "1" ] && [ "${jarfile}" = "d8.jar" ] && [ -n "${YVD_JVM_SOCK:-}" ] && [ -S "$YVD_JVM_SOCK" ] && [ -x "${YVD_JVM_CLIENT:-}" ]; then
    _yvd_d8_ok=1
    declare -a _yvd_d8_props=()
    for _yvd_opt in "${javaOpts[@]}"; do
        case "${_yvd_opt}" in
            -Xmx*|-XX:*)
                ;;
            -Dcom.android.tools.r8.emitRecordAnnotationsInDex|\
            -Dcom.android.tools.r8.emitPermittedSubclassesAnnotationsInDex|\
            -Dcom.android.tools.r8.enableListIterationRewriting=1|\
            -Dcom.android.tools.r8.dexContainerExperiment)
                _yvd_d8_props+=("-J${_yvd_opt#-}")
                ;;
            *)
                _yvd_d8_ok=0
                break
                ;;
        esac
    done
    if [ "$_yvd_d8_ok" = "1" ]; then
        "$YVD_JVM_CLIENT" --socket "$YVD_JVM_SOCK" --mode d8 -- "${_yvd_d8_props[@]}" "$@"
        yvd_rc=$?
        [ "$yvd_rc" -ne 99 ] && exit "$yvd_rc"
    fi
fi

if [ "${YVD_R8_ACCEL:-0}" = "1" ] && [ "${jarfile}" = "r8.jar" ] && [ -n "${YVD_JVM_SOCK:-}" ] && [ -S "$YVD_JVM_SOCK" ] && [ -x "${YVD_JVM_CLIENT:-}" ]; then
    _yvd_r8_ok=1
    declare -a _yvd_r8_props=()
    for _yvd_opt in "${javaOpts[@]}"; do
        case "${_yvd_opt}" in
            -Xmx*|-XX:*)
                ;;
            -Dcom.android.tools.r8.emitRecordAnnotationsInDex|\
            -Dcom.android.tools.r8.emitPermittedSubclassesAnnotationsInDex|\
            -Dcom.android.tools.r8.enableListIterationRewriting=1|\
            -Dcom.android.tools.r8.dexContainerExperiment)
                _yvd_r8_props+=("-J${_yvd_opt#-}")
                ;;
            *)
                _yvd_r8_ok=0
                break
                ;;
        esac
    done
    if [ "$_yvd_r8_ok" = "1" ]; then
        "$YVD_JVM_CLIENT" --socket "$YVD_JVM_SOCK" --mode r8 -- "${_yvd_r8_props[@]}" "$@"
        yvd_rc=$?
        [ "$yvd_rc" -ne 99 ] && exit "$yvd_rc"
    fi
fi

exec java "${javaOpts[@]}" -jar ${jardir}/${jarfile} "$@"
