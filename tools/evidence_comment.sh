#!/usr/bin/env bash
# Usage: evidence_comment.sh <issue> <evidence-sha>  -> prints the markdown evidence block
n="$1"; sha="$2"; base="https://github.com/6dainas/6DAiNAS-OS/blob/$sha/issue-$n"
cat <<MD
### 📸 Evidence: before → after

**Before — vulnerable (\`main\` @ \`0bce40d\`)**

![Issue #$n before the fix]($base/before.png?raw=true)

**After — fixed (\`fix/audit-p0\`)**

![Issue #$n after the fix]($base/after.png?raw=true)

<details><summary>Animated before → after (GIF)</summary>

![Issue #$n before and after]($base/before-after.gif?raw=true)

</details>

<sub>Images are stored on the [\`audit/evidence\`](https://github.com/6dainas/6DAiNAS-OS/tree/$sha/issue-$n) branch (commit \`${sha:0:7}\`) and show real command output recorded while fixing this issue.</sub>
MD
