package demo.kinds

import org.webrtc.VideoDecoder
import org.webrtc.VideoDecoderFactory

// A library type off the classpath leaves `?.let(::Wrap)` unresolved: the bare name is still this package's class.
class Wrap(private val inner: VideoDecoder) : VideoDecoder

class WrapFactory(private val factory: VideoDecoderFactory) {
    fun make(): VideoDecoder? = factory.createDecoder(1)?.let(::Wrap)
}
