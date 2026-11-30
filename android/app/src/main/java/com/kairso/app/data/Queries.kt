package com.kairso.app.data

import com.kairso.app.data.api.generated.KairsoApi
import com.kairso.app.data.api.generated.ModuleResponse
import com.kairso.app.data.api.generated.ProjectResponse
import com.kairso.app.data.api.generated.TaskResponse
import com.kairso.app.data.api.generated.WorkspaceMemberResponse

/** Follow `page`/`hasMore` envelopes until done (like web/lib/query/paged.ts `fetchAll`). */
suspend fun <T> fetchAll(limit: Int = 200, maxPages: Int = 5, page: suspend (page: Int, limit: Int) -> Pair<List<T>, Boolean>): List<T> {
    val out = mutableListOf<T>()
    var p = 1
    while (p <= maxPages) {
        val (items, more) = page(p, limit)
        out += items
        if (!more) break
        p++
    }
    return out
}

suspend fun KairsoApi.allMyTasks(ws: String, archived: Boolean? = null): List<TaskResponse> =
    fetchAll { p, l -> listMyTasks(ws, archived = archived, page = p, limit = l).let { it.items.orEmpty() to (it.hasMore == true) } }

suspend fun KairsoApi.allProjectTasks(ws: String, projectId: String, archived: Boolean? = false, parentId: String? = null): List<TaskResponse> =
    fetchAll { p, l ->
        listTasks(ws, projectId, archived = archived, parentId = parentId, page = p, limit = l).let { it.items.orEmpty() to (it.hasMore == true) }
    }

suspend fun KairsoApi.allProjects(ws: String): List<ProjectResponse> =
    fetchAll(100) { p, l -> listProjects(ws, page = p, limit = l).let { it.items.orEmpty() to (it.hasMore == true) } }

suspend fun KairsoApi.allModules(projectId: String): List<ModuleResponse> =
    fetchAll(100) { p, l -> listModules(projectId, page = p, limit = l).let { it.items.orEmpty() to (it.hasMore == true) } }

suspend fun KairsoApi.allMembers(ws: String): List<WorkspaceMemberResponse> =
    fetchAll(200) { p, l -> listWorkspaceMembers(ws, page = p, limit = l).let { it.items.orEmpty() to (it.hasMore == true) } }
