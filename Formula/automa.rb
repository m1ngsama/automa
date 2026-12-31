class Automa < Formula
  desc "Search native packages and manage Docker Compose projects"
  homepage "https://github.com/m1ngsama/automa"
  version "0.0.1"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/m1ngsama/automa/releases/download/v0.0.1/automa-darwin-arm64.zip"
      sha256 "8dd0817b5f266eb6c009c02c2de00cfb2902d99428f0c26e2d399034c0ae5b37"
    end
    on_intel do
      url "https://github.com/m1ngsama/automa/releases/download/v0.0.1/automa-darwin-amd64.zip"
      sha256 "6efd4bfdb0b6385ff85d983f80cc28656640616b5e06c2b49358f5f20be181d9"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/m1ngsama/automa/releases/download/v0.0.1/automa-linux-arm64.zip"
      sha256 "6ef60bb9557e8319b27537e5d49542f02986434d90443bf5bf4756e6bdd78e7a"
    end
    on_intel do
      url "https://github.com/m1ngsama/automa/releases/download/v0.0.1/automa-linux-amd64.zip"
      sha256 "09021c47002d773bce77b7dad46ef0c946a2c7f40ea63d63aeca1355e44ec812"
    end
  end

  def install
    bin.install "automa"
    pkgshare.install "THIRD-PARTY-NOTICES"
  end

  test do
    assert_equal "automa v#{version}", shell_output("#{bin}/automa --version").strip
  end
end
