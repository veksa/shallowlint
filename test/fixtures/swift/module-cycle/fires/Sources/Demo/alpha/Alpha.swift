// Files of one target see each other without imports, and Swift runs none of their code on load: a cycle between
// them is lazy, a warning.
let alphaDefault = Beta.base + 1
