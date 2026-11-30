<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

// Schema-only twin of backend-go/db/migrations/00139_admin_broadcasts.sql: notifications an admin sends to a list of
// mobiles, a saved segment or everyone. Written by the Go-only admin API (/api/admin/v1/broadcasts). No model here.
return new class extends Migration
{
    public function up(): void
    {
        Schema::create('admin_broadcasts', function (Blueprint $table) {
            $table->id();
            $table->json('title');
            $table->json('body')->nullable();
            $table->string('action_url')->nullable();
            $table->string('audience', 16);                  // all | segment | mobiles
            $table->json('audience_meta');
            $table->string('status', 16)->default('queued'); // queued | sending | sent | failed
            $table->unsignedBigInteger('cursor_user_id')->default(0);
            $table->unsignedInteger('recipients')->default(0);
            $table->unsignedBigInteger('created_by')->nullable();
            $table->dateTime('started_at')->nullable();
            $table->dateTime('finished_at')->nullable();
            $table->timestamps();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('admin_broadcasts');
    }
};
