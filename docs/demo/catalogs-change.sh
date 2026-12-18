#!/bin/sh
# Run, hidden, in the middle of catalogs.tape: someone on the team moves java-tools to Java 25.
set -eu
work=/tmp/sbx-kits
sed -i 's/version: "1.0.0"/version: "1.1.0"/; s/Java 21/Java 25/; s/JDK 21/JDK 25/' "$work/java-tools/java-tools.yaml"
git -C "$work" commit -q -am "java-tools: Java 25"
git -C "$work" push -q /srv/git/acme/sbx-kits.git main
