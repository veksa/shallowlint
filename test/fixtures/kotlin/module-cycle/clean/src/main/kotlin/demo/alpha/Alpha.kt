package demo.alpha

import demo.beta.Beta

class AlphaConfig(val size: Int)

fun alpha(beta: Beta) = beta.base + 1
