class TwMcp < Formula
  desc "Teamwork.com MCP server"
  homepage "https://github.com/Teamwork/mcp"
  version "1.63.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/Teamwork/mcp/releases/download/v1.63.0/tw-mcp_1.63.0_darwin_arm64.tar.gz"
      sha256 "c2183e64153fec6a99b980287625d38c284c3539fe1525057f79fdc747f196d6"
    else
      url "https://github.com/Teamwork/mcp/releases/download/v1.63.0/tw-mcp_1.63.0_darwin_amd64.tar.gz"
      sha256 "14a3eacb82ccab2530d90941c44d2838a331b7f64303f9de037bae87b65394cb"
    end
  end

  def install
    bin.install "tw-mcp"
  end

  test do
    assert_match "Usage", shell_output("#{bin}/tw-mcp -h", 2)
  end
end
