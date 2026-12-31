#!/bin/sh
[ "$1" = build ] && method=Desktop || method=RemakeDesktop
unity -batchmode -quit -projectPath . -executeMethod "Demo.Tools.Shipping.$method"
