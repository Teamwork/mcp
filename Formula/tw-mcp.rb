class TwMcp < Formula
  desc "Teamwork.com MCP server"
  homepage "https://github.com/Teamwork/mcp"
  version "2.0.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/Teamwork/mcp/releases/download/v2.0.0/tw-mcp_2.0.0_darwin_arm64.tar.gz"
      sha256 "3cd3fd8cd4e71e4872e557f98a00c0cf6b390ca12606b8aa8e7be5884ce63516"
    else
      url "https://github.com/Teamwork/mcp/releases/download/v2.0.0/tw-mcp_2.0.0_darwin_amd64.tar.gz"
      sha256 "7a36e8debe7983af0a24f69ef8e9e043194b41f3b2e52bfad058cd579daec153"
    end
  end

  def install
    bin.install "tw-mcp"
  end

  test do
    assert_match "Usage", shell_output("#{bin}/tw-mcp -h", 2)
  end
end
