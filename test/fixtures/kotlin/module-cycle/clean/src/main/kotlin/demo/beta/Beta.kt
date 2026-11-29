package demo.beta

import demo.alpha.AlphaConfig

class Beta(val base: Int) {
    fun scaled(config: AlphaConfig): Int = base
}
