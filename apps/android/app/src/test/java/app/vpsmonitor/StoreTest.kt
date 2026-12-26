package app.vpsmonitor

import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.io.FileNotFoundException

class StoreTest {
    @get:Rule val folder = TemporaryFolder()

    @Test fun atomicReadHasFirstChanceToRestoreBackup() {
        val base = File(folder.root, "profiles")
        val backup = folder.newFile("profiles.bak")
        val restored = readProfiles(base) {
            assertTrue(backup.exists())
            byteArrayOf(7)
        }
        assertArrayEquals(byteArrayOf(7), restored)
        assertThrows(FileNotFoundException::class.java) {
            readProfiles(base) { throw FileNotFoundException() }
        }
    }

    @Test fun interruptedFirstWriteDoesNotBlockStartup() {
        val base = File(folder.root, "profiles")
        folder.newFile("profiles.new")
        assertNull(readProfiles(base) { throw FileNotFoundException() })
        base.createNewFile()
        assertThrows(FileNotFoundException::class.java) {
            readProfiles(base) { throw FileNotFoundException() }
        }
    }
}
