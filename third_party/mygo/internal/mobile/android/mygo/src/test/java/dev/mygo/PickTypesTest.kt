package dev.mygo

import org.junit.Assert.assertEquals
import org.junit.Test

class PickTypesTest {
    // What MimeTypeMap answers on Android 15; older versions know fewer.
    private val types = mapOf(
        "yaml" to "application/yaml",
        "txt" to "text/plain",
        "png" to "image/png",
        "jpg" to "image/jpeg",
        "jpeg" to "image/jpeg",
    )

    @Test
    fun textFilesShowEveryFile() {
        // Downloads may say application/octet-stream for a .yaml, and conf has
        // no type: a filter would grey out the files asked for.
        assertEquals(listOf("*/*"), pickTypes(listOf("yaml", "yml", "txt", "conf"), types::get))
        assertEquals(listOf("*/*"), pickTypes(listOf("yaml"), types::get))
    }

    @Test
    fun unknownExtensionShowsEveryFile() {
        assertEquals(listOf("*/*"), pickTypes(listOf("bowel"), types::get))
        assertEquals(listOf("*/*"), pickTypes(emptyList(), types::get))
    }

    @Test
    fun picturesStayFiltered() {
        assertEquals(listOf("image/png", "image/jpeg"), pickTypes(listOf("PNG", "jpg", "jpeg"), types::get))
    }

    @Test
    fun pictureWithUnknownTypeShowsEveryFile() {
        assertEquals(listOf("*/*"), pickTypes(listOf("png", "heic"), types::get))
    }
}
