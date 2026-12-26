class Noecho < Formula
  desc "Stateful semantic delta engine and anti-thrash circuit breaker for AI coding agents"
  homepage "https://github.com/toddsky04-alt/noecho"
  license "MIT"
  version "0.2.0"

  # Update url & sha256 automatically via GoReleaser or on tag publish.
  url "https://github.com/toddsky04-alt/noecho/archive/refs/tags/v0.2.0.tar.gz"
  head "https://github.com/toddsky04-alt/noecho.git", branch: "main"

  depends_on "go" => :build

  def install
    ldflags = %W[
      -s -w
      -X main.version=#{version}
      -X main.commit=homebrew
    ]
    system "go", "build", *std_go_args(ldflags: ldflags), "./cmd/noecho"
  end

  test do
    assert_match "noecho", shell_output("#{bin}/noecho version")
    assert_match "FIXED (-2):", shell_output("#{bin}/noecho demo")
  end
end
