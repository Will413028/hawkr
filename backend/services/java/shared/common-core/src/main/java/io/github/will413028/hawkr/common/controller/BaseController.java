package io.github.will413028.hawkr.common.controller;

import com.baomidou.mybatisplus.core.conditions.query.QueryWrapper;
import com.baomidou.mybatisplus.core.metadata.IPage;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import com.baomidou.mybatisplus.extension.service.IService;
import io.github.will413028.hawkr.common.utils.PageUtils;
import io.github.will413028.hawkr.common.utils.R;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.web.bind.annotation.*;

import java.util.Arrays;
import java.util.Map;

public abstract class BaseController<S extends IService<T>, T> {
    @Autowired
    protected S baseService;

    @GetMapping("/list")
    public R list(@RequestParam Map<String, Object> params) {
        IPage<T> page = getPage(params);
        QueryWrapper<T> wrapper = getQueryWrapper(params);
        IPage<T> result = baseService.page(page, wrapper);
        return R.ok().put("page", new PageUtils(result));
    }

    @GetMapping("/info/{id}")
    public R info(@PathVariable("id") Long id) {
        T entity = baseService.getById(id);
        return R.ok().put("data", entity);
    }

    @PostMapping("/save")
    public R save(@RequestBody T entity) {
        baseService.save(entity);
        return R.ok();
    }

    @PutMapping("/update")
    public R update(@RequestBody T entity) {
        baseService.updateById(entity);
        return R.ok();
    }

    @DeleteMapping("/delete")
    public R delete(@RequestBody Long[] ids) {
        baseService.removeByIds(Arrays.asList(ids));
        return R.ok();
    }

    protected IPage<T> getPage(Map<String, Object> params) {
        long currPage = 1;
        long limit = 10;

        if (params.get("page") != null) {
            currPage = Long.parseLong(params.get("page").toString());
        }
        if (params.get("limit") != null) {
            limit = Long.parseLong(params.get("limit").toString());
        }

        return new Page<>(currPage, limit);
    }

    protected QueryWrapper<T> getQueryWrapper(Map<String, Object> params) {
        return new QueryWrapper<>();
    }
}
