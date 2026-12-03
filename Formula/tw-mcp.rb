class TwMcp < Formula
  desc "Teamwork.com MCP server"
  homepage "https://github.com/Teamwork/mcp"
  version "1.65.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/Teamwork/mcp/releases/download/v1.65.0/tw-mcp_1.65.0_darwin_arm64.tar.gz"
      sha256 "3bbb36f6c80169767ba732c9a28c12c8409c6007559bd4b26cd33a3b6f0a9f01"
    else
      url "https://github.com/Teamwork/mcp/releases/download/v1.65.0/tw-mcp_1.65.0_darwin_amd64.tar.gz"
      sha256 "09f376c8aad235685dc5318db73214e3a53a891b73380d16ca9e0bb0c4e66a69"
    end
  end

  def install
    bin.install "tw-mcp"
  end

  test do
    assert_match "Usage", shell_output("#{bin}/tw-mcp -h", 2)
  end
end
