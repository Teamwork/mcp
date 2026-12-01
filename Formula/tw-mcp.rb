class TwMcp < Formula
  desc "Teamwork.com MCP server"
  homepage "https://github.com/Teamwork/mcp"
  version "1.64.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/Teamwork/mcp/releases/download/v1.64.0/tw-mcp_1.64.0_darwin_arm64.tar.gz"
      sha256 "fe1c711f3e35595a8ed62d63d19524be1d4a4e3dc09a468d97c31fde82298c1c"
    else
      url "https://github.com/Teamwork/mcp/releases/download/v1.64.0/tw-mcp_1.64.0_darwin_amd64.tar.gz"
      sha256 "3ca2ded3115dff3f0f430d576c90c60fc840ffdd0dc7bed69c484e7b7d8720ab"
    end
  end

  def install
    bin.install "tw-mcp"
  end

  test do
    assert_match "Usage", shell_output("#{bin}/tw-mcp -h", 2)
  end
end
