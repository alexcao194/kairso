package com.kairso.app.data.update

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class NewestApkTest {
    private fun apk(name: String) = GhAsset(name, 5, "sha256:ab", "https://github.com/x/$name")

    @Test
    fun picksTheHighestBuildAndSkipsReleasesWithoutAnApk() {
        val found = newestApk(
            listOf(
                GhRelease(),
                GhRelease(assets = listOf(apk("kairso-2.10.0-38.aab"), apk("kairso-2.10.0-38-mapping.zip"), apk("SHA256SUMS.txt"))),
                GhRelease(assets = listOf(apk("kairso-2.9.0-37.apk"))),
                GhRelease(assets = listOf(apk("kairso-2.8.0-36.apk"))),
            ),
        )
        assertEquals(AppUpdate("2.9.0", 37, "https://github.com/x/kairso-2.9.0-37.apk", 5, "ab"), found)
    }

    @Test
    fun ignoresDraftsPrereleasesAndPlainHttp() {
        assertNull(
            newestApk(
                listOf(
                    GhRelease(draft = true, assets = listOf(apk("kairso-3.0.0-50.apk"))),
                    GhRelease(prerelease = true, assets = listOf(apk("kairso-3.0.0-51.apk"))),
                    GhRelease(assets = listOf(apk("kairso-3.0.0-52.apk").copy(browser_download_url = "http://x/kairso-3.0.0-52.apk"))),
                ),
            ),
        )
    }
}
