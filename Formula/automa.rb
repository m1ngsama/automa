class Automa < Formula
  desc "Search native packages and manage Docker Compose projects"
  homepage "https://github.com/m1ngsama/automa"
  version "0.1.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/m1ngsama/automa/releases/download/v0.1.0/automa-darwin-arm64.zip"
      sha256 "42a7054a8c9a21c0b30ba65a3384ac7d863c402b1c28cbd88a8ed4bb300dd0be"
    end
    on_intel do
      url "https://github.com/m1ngsama/automa/releases/download/v0.1.0/automa-darwin-amd64.zip"
      sha256 "e8a9c1d6a96504f2f5095652268c0ffc16aeaba497dce990b38c44742f18931f"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/m1ngsama/automa/releases/download/v0.1.0/automa-linux-arm64.zip"
      sha256 "f99ef63240777f3798746ff6fa84f7a4d0676bdee88cabebfc551bc71580224c"
    end
    on_intel do
      url "https://github.com/m1ngsama/automa/releases/download/v0.1.0/automa-linux-amd64.zip"
      sha256 "fba1607fe910d2cb5f9664e712dd9123670f84cc5f3ba5b3f9c181e401207ae1"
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
