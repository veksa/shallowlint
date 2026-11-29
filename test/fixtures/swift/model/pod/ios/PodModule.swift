public final class PodModule {
    public var title = ""
    private var view: PodView?

    public init() {}

    public func attach() {
        let view = PodView()
        view.title = title
        view.onTap = { [weak self] in self?.title = "tapped" }
        self.view = view
    }
}

final class PodView {
    var title = ""
    var onTap: (() -> Void)?
}
