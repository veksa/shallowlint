package demo.kinds

import kotlinx.serialization.Serializable

// A library annotation: unresolved with no classpath, still read by its written name.
@Serializable
class Wire(var id: Int)
