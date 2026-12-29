# Clean Windows reader prerequisite test

Manual CI runs the pinned Kiwix reader inside a disposable Windows Server Core container with the three MSVC runtime DLLs initially absent. It verifies the official Microsoft installer and installs it only in that disposable container, then executes Kiwix and reads an original synthetic ZIM article. The host system runtime is not changed. This is native Windows-container evidence, not Windows desktop hardware acceptance.

fixture.zim is an original CarryOnDrive test article generated for this regression, not a downloaded collection or user document. Its text is: CarryOnDrive clean Windows reader test 2026. SHA256: 709efd2c4947ebe67c8da745f21d6ca2e9d7078a648c92e73281b5eb6ebc843c
