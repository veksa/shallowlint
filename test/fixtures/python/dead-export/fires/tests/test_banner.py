from demo.banner import banner


def test_banner() -> None:
    assert banner("Ann") == "*** Ann ***"
